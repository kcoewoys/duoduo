package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"github.com/rivo/uniseg"
	"golang.org/x/text/unicode/norm"
)

//go:embed schema.sql
var schema string

const (
	contentTTL = 24 * time.Hour
	deleteTTL  = 48 * time.Hour
	queueKey   = "queue:active"
	expiresKey = "queue:expires"
	eventsKey  = "queue:events"
)

type Config struct {
	Addr            string
	MySQLDSN        string
	RedisAddr       string
	RedisPassword   string
	DeviceSecret    string
	TurnstileSecret string
}

type App struct {
	cfg        Config
	db         *sql.DB
	rdb        *redis.Client
	log        *slog.Logger
	server     *http.Server
	hub        *hub
	queueData  atomic.Value
	claimGates sync.Map
	requests   *prometheus.CounterVec
	durations  *prometheus.HistogramVec
	claims     *prometheus.CounterVec
	sseGauge   prometheus.Gauge
}

type queueItem struct {
	ID        string    `json:"id"`
	Body      string    `json:"body"`
	OwnerID   string    `json:"ownerId"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	BodyHash  string    `json:"-"`
}

type event struct {
	Type string     `json:"type"`
	ID   string     `json:"id,omitempty"`
	Item *queueItem `json:"item,omitempty"`
}

type hub struct {
	mu      sync.RWMutex
	clients map[chan []byte]struct{}
}

func newHub() *hub { return &hub{clients: make(map[chan []byte]struct{})} }

func (h *hub) add() chan []byte {
	c := make(chan []byte, 16)
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	return c
}

func (h *hub) remove(c chan []byte) {
	h.mu.Lock()
	delete(h.clients, c)
	close(c)
	h.mu.Unlock()
}

func (h *hub) broadcast(payload []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		select {
		case c <- payload:
		default:
		}
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func New(logger *slog.Logger) (*App, error) {
	cfg := Config{
		Addr:            env("APP_ADDR", ":8080"),
		MySQLDSN:        env("MYSQL_DSN", "duoduo:duoduo@tcp(127.0.0.1:3306)/duoduo?parseTime=true&charset=utf8mb4&loc=UTC"),
		RedisAddr:       env("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:   os.Getenv("REDIS_PASSWORD"),
		DeviceSecret:    env("DEVICE_SECRET", "development-only-change-me"),
		TurnstileSecret: env("TURNSTILE_SECRET_KEY", "1x0000000000000000000000000000000AA"),
	}
	db, err := sql.Open("mysql", cfg.MySQLDSN)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(80)
	db.SetMaxIdleConns(20)
	db.SetConnMaxLifetime(3 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("mysql: %w", err)
	}
	for _, statement := range strings.Split(schema, ";") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, statement); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("schema: %w", err)
		}
	}
	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, PoolSize: 512, MinIdleConns: 32})
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = db.Close()
		_ = rdb.Close()
		return nil, fmt.Errorf("redis: %w", err)
	}

	a := &App{cfg: cfg, db: db, rdb: rdb, log: logger, hub: newHub()}
	a.initMetrics()
	if err := a.syncCache(ctx); err != nil {
		return nil, fmt.Errorf("同步队列: %w", err)
	}
	if err := a.refreshQueueData(ctx); err != nil {
		return nil, fmt.Errorf("读取队列: %w", err)
	}
	a.startSubscriber()
	router := a.routes()
	a.server = &http.Server{Addr: cfg.Addr, Handler: router, ReadHeaderTimeout: 5 * time.Second}
	return a, nil
}

func (a *App) initMetrics() {
	a.requests = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "duoduo_http_requests_total", Help: "HTTP 请求总数"}, []string{"method", "route", "status"})
	a.durations = prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "duoduo_http_duration_seconds", Help: "HTTP 请求耗时"}, []string{"method", "route"})
	a.claims = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "duoduo_claims_total", Help: "领取结果"}, []string{"result"})
	a.sseGauge = prometheus.NewGauge(prometheus.GaugeOpts{Name: "duoduo_sse_connections", Help: "当前 SSE 连接数"})
	prometheus.MustRegister(a.requests, a.durations, a.claims, a.sseGauge)
}

func (a *App) routes() *gin.Engine {
	gin.SetMode(env("GIN_MODE", gin.ReleaseMode))
	r := gin.New()
	r.Use(gin.Recovery(), a.metricsMiddleware(), a.requestLogMiddleware())
	r.GET("/healthz", a.health)
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))
	api := r.Group("/api")
	api.POST("/device", a.device)
	api.GET("/queue", a.queue)
	api.POST("/contents", a.createContent)
	api.POST("/contents/:id/claim", a.claimContent)
	api.GET("/stats", a.stats)
	api.GET("/me", a.me)
	api.GET("/events", a.events)
	return r
}

func (a *App) ListenAndServe() error {
	a.log.Info("服务已启动", "addr", a.cfg.Addr)
	err := a.server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (a *App) Shutdown(ctx context.Context) error { return a.server.Shutdown(ctx) }
func (a *App) Close()                             { _ = a.rdb.Close(); _ = a.db.Close() }

func (a *App) metricsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unknown"
		}
		a.requests.WithLabelValues(c.Request.Method, route, strconv.Itoa(c.Writer.Status())).Inc()
		a.durations.WithLabelValues(c.Request.Method, route).Observe(time.Since(started).Seconds())
	}
}

func (a *App) requestLogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		route := c.FullPath()
		status := c.Writer.Status()
		// ponytail: successful hot-path requests stay in metrics; add sampled access logs only if operations need them.
		if (route == "/api/queue" && status < 500) || (route == "/api/contents/:id/claim" && status == http.StatusConflict) {
			return
		}
		a.log.Info("http", "method", c.Request.Method, "path", c.FullPath(), "status", c.Writer.Status(), "duration_ms", time.Since(started).Milliseconds())
	}
}

func (a *App) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
	defer cancel()
	if err := a.db.PingContext(ctx); err != nil {
		c.JSON(503, gin.H{"ok": false})
		return
	}
	if err := a.rdb.Ping(ctx).Err(); err != nil {
		c.JSON(503, gin.H{"ok": false})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func writeError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

func (a *App) deviceID(c *gin.Context) (string, bool) {
	raw := strings.TrimSpace(c.GetHeader("X-Fingerprint"))
	if raw == "" || len(raw) > 512 {
		writeError(c, 401, "DEVICE_REQUIRED", "无法识别当前设备")
		return "", false
	}
	mac := hmac.New(sha256.New, []byte(a.cfg.DeviceSecret))
	_, _ = mac.Write([]byte(raw))
	return "dev_" + hex.EncodeToString(mac.Sum(nil))[:24], true
}

func (a *App) ensureDevice(ctx context.Context, id string) error {
	_, err := a.db.ExecContext(ctx, `INSERT INTO devices (id) VALUES (?) ON DUPLICATE KEY UPDATE id=id`, id)
	return err
}

func (a *App) device(c *gin.Context) {
	id, ok := a.deviceID(c)
	if !ok {
		return
	}
	if err := a.ensureDevice(c.Request.Context(), id); err != nil {
		writeError(c, 503, "DATABASE_UNAVAILABLE", "服务暂时不可用")
		return
	}
	c.JSON(200, gin.H{"id": id, "recoverable": !strings.HasPrefix(c.GetHeader("X-Fingerprint"), "tmp:")})
}

func normalizeBody(input string) (string, error) {
	input = strings.TrimSpace(strings.ReplaceAll(input, "\r\n", "\n"))
	input = norm.NFC.String(input)
	if input == "" {
		return "", errors.New("内容不能为空")
	}
	if !utf8.ValidString(input) {
		return "", errors.New("内容编码无效")
	}
	if uniseg.GraphemeClusterCount(input) > 100 {
		return "", errors.New("内容不能超过 100 个字符")
	}
	return input, nil
}

func contentHash(body string) [32]byte { return sha256.Sum256([]byte(body)) }

func randomID() (string, error) {
	const chars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	b := make([]byte, 10)
	raw := make([]byte, 10)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = chars[int(raw[i])%len(chars)]
	}
	return string(b), nil
}

func (a *App) queue(c *gin.Context) {
	if _, ok := a.deviceID(c); !ok {
		return
	}
	payload, _ := a.queueData.Load().([]byte)
	c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
}

func (a *App) refreshQueueData(ctx context.Context) error {
	items, err := a.queueItems(ctx)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(gin.H{"items": items})
	if err == nil {
		a.queueData.Store(payload)
	}
	return err
}

var queueScript = redis.NewScript(`
local expired = redis.call('ZRANGEBYSCORE', KEYS[2], '-inf', ARGV[1])
for _, id in ipairs(expired) do
  redis.call('ZREM', KEYS[1], id)
  redis.call('ZREM', KEYS[2], id)
  redis.call('DEL', 'content:' .. id)
end
local ids = redis.call('ZRANGE', KEYS[1], 0, 9)
local values = {}
for _, id in ipairs(ids) do
  local value = redis.call('GET', 'content:' .. id)
  if value then table.insert(values, value) end
end
return values`)

func (a *App) queueItems(ctx context.Context) ([]queueItem, error) {
	now := time.Now().UTC()
	values, err := queueScript.Run(ctx, a.rdb, []string{queueKey, expiresKey}, now.UnixMilli()).Slice()
	if err != nil {
		return nil, err
	}
	items := make([]queueItem, 0, len(values))
	for _, value := range values {
		if value == nil {
			continue
		}
		var item queueItem
		if json.Unmarshal([]byte(value.(string)), &item) == nil && item.ExpiresAt.After(now) && item.Status == "active" {
			items = append(items, item)
		}
	}
	return items, nil
}

type createRequest struct {
	Body           string `json:"body"`
	TurnstileToken string `json:"turnstileToken"`
}

func (a *App) createContent(c *gin.Context) {
	deviceID, ok := a.deviceID(c)
	if !ok {
		return
	}
	if err := a.rdb.Ping(c.Request.Context()).Err(); err != nil {
		writeError(c, 503, "REDIS_UNAVAILABLE", "发布暂时不可用")
		return
	}
	var request createRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, 400, "INVALID_REQUEST", "请求格式错误")
		return
	}
	body, err := normalizeBody(request.Body)
	if err != nil {
		writeError(c, 422, "INVALID_CONTENT", err.Error())
		return
	}
	hash := contentHash(body)
	hashHex := hex.EncodeToString(hash[:])
	dedupeKey := "dedupe:" + deviceID + ":" + hashHex
	reserved, err := a.rdb.SetNX(c.Request.Context(), dedupeKey, "1", contentTTL).Result()
	if err != nil {
		writeError(c, 503, "REDIS_UNAVAILABLE", "发布暂时不可用")
		return
	}
	if !reserved {
		a.recordDuplicate(c.Request.Context(), deviceID)
		writeError(c, 409, "DUPLICATE_CONTENT", "相同内容仍在有效期内")
		return
	}
	keepDedupe := false
	defer func() {
		if !keepDedupe {
			_ = a.rdb.Del(context.Background(), dedupeKey).Err()
		}
	}()

	challenge, err := a.rdb.Exists(c.Request.Context(), "captcha:"+deviceID).Result()
	if err != nil {
		writeError(c, 503, "REDIS_UNAVAILABLE", "发布暂时不可用")
		return
	}
	if challenge > 0 {
		if request.TurnstileToken == "" {
			writeError(c, 403, "CAPTCHA_REQUIRED", "请先完成人机验证")
			return
		}
		if ok := a.verifyTurnstile(c.Request.Context(), request.TurnstileToken, c.ClientIP()); !ok {
			writeError(c, 403, "CAPTCHA_INVALID", "人机验证失败，请重试")
			return
		}
		_ = a.rdb.Del(c.Request.Context(), "captcha:"+deviceID, "duplicates:"+deviceID).Err()
	}
	rateToken, rateErr := a.reserveRate(c.Request.Context(), deviceID)
	if rateErr != nil {
		code, message := "RATE_LIMITED", "发布过于频繁，请稍后再试"
		if errors.Is(rateErr, errDailyLimit) {
			code, message = "DAILY_LIMIT", "今日发布额度已用完"
		}
		writeError(c, 429, code, message)
		return
	}
	keepRate := false
	defer func() {
		if !keepRate {
			a.releaseRate(context.Background(), deviceID, rateToken)
		}
	}()

	id, err := randomID()
	if err != nil {
		writeError(c, 500, "INTERNAL", "发布失败")
		return
	}
	now := time.Now().UTC()
	item := queueItem{ID: id, Body: body, OwnerID: deviceID, Status: "active", CreatedAt: now, ExpiresAt: now.Add(contentTTL), BodyHash: hashHex}
	tx, err := a.db.BeginTx(c.Request.Context(), nil)
	if err != nil {
		writeError(c, 503, "DATABASE_UNAVAILABLE", "发布暂时不可用")
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(c.Request.Context(), `INSERT INTO devices (id) VALUES (?) ON DUPLICATE KEY UPDATE id=id`, deviceID); err == nil {
		_, err = tx.ExecContext(c.Request.Context(), `INSERT INTO contents (id, owner_device_id, body, body_hash, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`, id, deviceID, body, hash[:], now, item.ExpiresAt)
	}
	if err == nil {
		_, err = tx.ExecContext(c.Request.Context(), `UPDATE devices SET published_count=published_count+1 WHERE id=?`, deviceID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		writeError(c, 503, "DATABASE_UNAVAILABLE", "发布暂时不可用")
		return
	}
	keepDedupe, keepRate = true, true
	if err := a.cacheItem(c.Request.Context(), item); err != nil {
		a.log.Error("缓存发布内容失败", "id", id, "error", err)
	}
	a.publish(c.Request.Context(), event{Type: "published", Item: &item})
	c.JSON(201, gin.H{"item": item})
}

var errDailyLimit = errors.New("daily limit")

func (a *App) reserveRate(ctx context.Context, deviceID string) (string, error) {
	now := time.Now()
	token, err := randomID()
	if err != nil {
		return "", err
	}
	minuteKey := "rate:minute:" + deviceID
	script := redis.NewScript(`redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[1]); if redis.call('ZCARD', KEYS[1]) >= 10 then return 0 end; redis.call('ZADD', KEYS[1], ARGV[2], ARGV[3]); redis.call('EXPIRE', KEYS[1], 61); return 1`)
	allowed, err := script.Run(ctx, a.rdb, []string{minuteKey}, now.Add(-time.Minute).UnixMilli(), now.UnixMilli(), token).Int()
	if err != nil || allowed == 0 {
		return "", fmt.Errorf("minute limit")
	}
	loc, _ := time.LoadLocation("Asia/Shanghai")
	localNow := now.In(loc)
	tomorrow := time.Date(localNow.Year(), localNow.Month(), localNow.Day()+1, 0, 0, 0, 0, loc)
	dailyKey := "rate:daily:" + deviceID + ":" + localNow.Format("20060102")
	count, err := a.rdb.Incr(ctx, dailyKey).Result()
	if err != nil {
		_ = a.rdb.ZRem(ctx, minuteKey, token).Err()
		return "", err
	}
	_ = a.rdb.Expire(ctx, dailyKey, time.Until(tomorrow)+time.Minute).Err()
	if count > 300 {
		_ = a.rdb.Decr(ctx, dailyKey).Err()
		_ = a.rdb.ZRem(ctx, minuteKey, token).Err()
		return "", errDailyLimit
	}
	return token, nil
}

func (a *App) releaseRate(ctx context.Context, deviceID, token string) {
	now := time.Now()
	loc, _ := time.LoadLocation("Asia/Shanghai")
	localNow := now.In(loc)
	dailyKey := "rate:daily:" + deviceID + ":" + localNow.Format("20060102")
	pipe := a.rdb.Pipeline()
	pipe.ZRem(ctx, "rate:minute:"+deviceID, token)
	pipe.Decr(ctx, dailyKey)
	_, _ = pipe.Exec(ctx)
}

func (a *App) recordDuplicate(ctx context.Context, deviceID string) {
	key := "duplicates:" + deviceID
	count, err := a.rdb.Incr(ctx, key).Result()
	if err != nil {
		return
	}
	_ = a.rdb.Expire(ctx, key, 10*time.Minute).Err()
	if count >= 2 {
		_ = a.rdb.Set(ctx, "captcha:"+deviceID, "1", 10*time.Minute).Err()
	}
}

func (a *App) verifyTurnstile(ctx context.Context, token, ip string) bool {
	form := url.Values{"secret": {a.cfg.TurnstileSecret}, "response": {token}, "remoteip": {ip}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://challenges.cloudflare.com/turnstile/v0/siteverify", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	var result struct {
		Success bool `json:"success"`
	}
	return json.Unmarshal(body, &result) == nil && result.Success
}

func (a *App) cacheItem(ctx context.Context, item queueItem) error {
	payload, _ := json.Marshal(item)
	pipe := a.rdb.Pipeline()
	pipe.Set(ctx, "content:"+item.ID, payload, deleteTTL)
	pipe.ZAdd(ctx, queueKey, redis.Z{Score: float64(item.CreatedAt.UnixMicro()), Member: item.ID})
	pipe.ZAdd(ctx, expiresKey, redis.Z{Score: float64(item.ExpiresAt.UnixMilli()), Member: item.ID})
	_, err := pipe.Exec(ctx)
	return err
}

func (a *App) claimContent(c *gin.Context) {
	deviceID, ok := a.deviceID(c)
	if !ok {
		return
	}
	id := c.Param("id")
	if len(id) != 10 {
		writeError(c, 404, "NOT_FOUND", "内容不存在")
		return
	}
	if _, loaded := a.claimGates.LoadOrStore(id, struct{}{}); loaded {
		a.claims.WithLabelValues("conflict").Inc()
		writeError(c, 409, "ALREADY_CLAIMED", "内容已被领取")
		return
	}
	releaseLocalGate := true
	defer func() {
		if releaseLocalGate {
			a.claimGates.Delete(id)
		}
	}()
	lockKey := "claim:" + id
	locked, err := a.rdb.SetNX(c.Request.Context(), lockKey, deviceID, 10*time.Second).Result()
	if err != nil {
		writeError(c, 503, "REDIS_UNAVAILABLE", "领取暂时不可用")
		return
	}
	if !locked {
		a.claims.WithLabelValues("conflict").Inc()
		writeError(c, 409, "ALREADY_CLAIMED", "内容已被领取")
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = a.rdb.Del(context.Background(), lockKey).Err()
		}
	}()

	tx, err := a.db.BeginTx(c.Request.Context(), nil)
	if err != nil {
		writeError(c, 503, "DATABASE_UNAVAILABLE", "领取暂时不可用")
		return
	}
	defer tx.Rollback()
	var owner, body, status string
	var expires time.Time
	var hash []byte
	err = tx.QueryRowContext(c.Request.Context(), `SELECT owner_device_id, body, body_hash, status, expires_at FROM contents WHERE id=? FOR UPDATE`, id).Scan(&owner, &body, &hash, &status, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(c, 404, "NOT_FOUND", "内容不存在")
		return
	}
	if err != nil {
		writeError(c, 503, "DATABASE_UNAVAILABLE", "领取暂时不可用")
		return
	}
	if owner == deviceID {
		writeError(c, 403, "OWN_CONTENT", "不能领取自己发布的内容")
		return
	}
	if status != "active" {
		a.claims.WithLabelValues("conflict").Inc()
		writeError(c, 409, "ALREADY_CLAIMED", "内容已被领取")
		return
	}
	if !expires.After(time.Now().UTC()) {
		writeError(c, 410, "EXPIRED", "内容已过期")
		return
	}
	if _, err = tx.ExecContext(c.Request.Context(), `INSERT INTO devices (id) VALUES (?) ON DUPLICATE KEY UPDATE id=id`, deviceID); err == nil {
		_, err = tx.ExecContext(c.Request.Context(), `UPDATE contents SET status='claimed', claimed_by=?, claimed_at=? WHERE id=? AND status='active'`, deviceID, time.Now().UTC(), id)
	}
	if err == nil {
		_, err = tx.ExecContext(c.Request.Context(), `UPDATE devices SET claimed_count=claimed_count+1 WHERE id=?`, deviceID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		writeError(c, 503, "DATABASE_UNAVAILABLE", "领取暂时不可用")
		return
	}
	committed = true
	releaseLocalGate = false
	time.AfterFunc(30*time.Second, func() { a.claimGates.Delete(id) })
	pipe := a.rdb.Pipeline()
	pipe.ZRem(c.Request.Context(), queueKey, id)
	pipe.ZRem(c.Request.Context(), expiresKey, id)
	pipe.Del(c.Request.Context(), "content:"+id)
	pipe.Del(c.Request.Context(), "dedupe:"+owner+":"+hex.EncodeToString(hash))
	pipe.Set(c.Request.Context(), lockKey, deviceID, deleteTTL)
	_, _ = pipe.Exec(c.Request.Context())
	a.claims.WithLabelValues("success").Inc()
	a.publish(c.Request.Context(), event{Type: "claimed", ID: id})
	c.JSON(200, gin.H{"id": id, "body": body, "status": "claimed"})
}

func (a *App) me(c *gin.Context) {
	deviceID, ok := a.deviceID(c)
	if !ok {
		return
	}
	if err := a.ensureDevice(c.Request.Context(), deviceID); err != nil {
		writeError(c, 503, "DATABASE_UNAVAILABLE", "用户数据暂时不可用")
		return
	}
	var published, claimed uint64
	if err := a.db.QueryRowContext(c.Request.Context(), `SELECT published_count, claimed_count FROM devices WHERE id=?`, deviceID).Scan(&published, &claimed); err != nil {
		writeError(c, 503, "DATABASE_UNAVAILABLE", "用户数据暂时不可用")
		return
	}
	c.JSON(200, gin.H{"deviceId": deviceID, "publishedCount": published, "claimedCount": claimed})
}

func shanghaiDayRange(now time.Time) (time.Time, time.Time) {
	loc := time.FixedZone("Asia/Shanghai", 8*60*60)
	local := now.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return start.UTC(), start.Add(24 * time.Hour).UTC()
}

func (a *App) stats(c *gin.Context) {
	if _, ok := a.deviceID(c); !ok {
		return
	}
	start, end := shanghaiDayRange(time.Now())
	var participants uint64
	if err := a.db.QueryRowContext(c.Request.Context(), `SELECT COUNT(DISTINCT owner_device_id) FROM contents WHERE created_at>=? AND created_at<?`, start, end).Scan(&participants); err != nil {
		writeError(c, 503, "DATABASE_UNAVAILABLE", "参与人数暂时不可用")
		return
	}
	c.JSON(200, gin.H{"todayParticipants": participants})
}

func (a *App) events(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	client := a.hub.add()
	a.sseGauge.Inc()
	defer func() { a.hub.remove(client); a.sseGauge.Dec() }()
	c.Stream(func(w io.Writer) bool {
		select {
		case payload := <-client:
			c.SSEvent("queue", string(payload))
			return true
		case <-time.After(20 * time.Second):
			c.SSEvent("ping", "{}")
			return true
		case <-c.Request.Context().Done():
			return false
		}
	})
}

func (a *App) publish(ctx context.Context, e event) {
	payload, _ := json.Marshal(e)
	if err := a.rdb.Publish(ctx, eventsKey, payload).Err(); err != nil {
		a.log.Error("广播失败", "error", err)
	}
}

func (a *App) startSubscriber() {
	go func() {
		pubsub := a.rdb.Subscribe(context.Background(), eventsKey)
		defer pubsub.Close()
		for message := range pubsub.Channel() {
			if err := a.refreshQueueData(context.Background()); err != nil {
				a.log.Error("刷新队列缓存失败", "error", err)
			}
			a.hub.broadcast([]byte(message.Payload))
		}
	}()
}

func (a *App) syncCache(ctx context.Context) error {
	rows, err := a.db.QueryContext(ctx, `SELECT id, owner_device_id, body, HEX(body_hash), created_at, expires_at FROM contents WHERE status='active' AND expires_at>UTC_TIMESTAMP(6) ORDER BY created_at`)
	if err != nil {
		return err
	}
	defer rows.Close()
	pipe := a.rdb.Pipeline()
	for rows.Next() {
		var item queueItem
		if err := rows.Scan(&item.ID, &item.OwnerID, &item.Body, &item.BodyHash, &item.CreatedAt, &item.ExpiresAt); err != nil {
			return err
		}
		item.Status = "active"
		payload, _ := json.Marshal(item)
		pipe.Set(ctx, "content:"+item.ID, payload, time.Until(item.CreatedAt.Add(deleteTTL)))
		pipe.ZAdd(ctx, queueKey, redis.Z{Score: float64(item.CreatedAt.UnixMicro()), Member: item.ID})
		pipe.ZAdd(ctx, expiresKey, redis.Z{Score: float64(item.ExpiresAt.UnixMilli()), Member: item.ID})
		pipe.Set(ctx, "dedupe:"+item.OwnerID+":"+strings.ToLower(item.BodyHash), "1", time.Until(item.ExpiresAt))
	}
	_, err = pipe.Exec(ctx)
	return err
}

func (a *App) RunJobs(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.cleanup(ctx)
			if err := a.refreshQueueData(ctx); err != nil {
				a.log.Error("刷新队列缓存失败", "error", err)
			}
		case <-ctx.Done():
			return
		}
	}
}

func (a *App) cleanup(ctx context.Context) {
	rows, err := a.db.QueryContext(ctx, `SELECT id, owner_device_id, HEX(body_hash) FROM contents WHERE status='active' AND expires_at<=UTC_TIMESTAMP(6) LIMIT 1000`)
	if err != nil {
		a.log.Error("查询过期内容失败", "error", err)
		return
	}
	type expiredRow struct{ id, owner, hash string }
	var expired []expiredRow
	for rows.Next() {
		var row expiredRow
		_ = rows.Scan(&row.id, &row.owner, &row.hash)
		expired = append(expired, row)
	}
	rows.Close()
	for _, row := range expired {
		_, _ = a.db.ExecContext(ctx, `UPDATE contents SET status='expired' WHERE id=? AND status='active'`, row.id)
		pipe := a.rdb.Pipeline()
		pipe.Del(ctx, "content:"+row.id, "dedupe:"+row.owner+":"+strings.ToLower(row.hash))
		pipe.ZRem(ctx, queueKey, row.id)
		pipe.ZRem(ctx, expiresKey, row.id)
		_, _ = pipe.Exec(ctx)
		a.publish(ctx, event{Type: "expired", ID: row.id})
	}
	if _, err := a.db.ExecContext(ctx, `DELETE FROM contents WHERE created_at<=UTC_TIMESTAMP(6)-INTERVAL 48 HOUR LIMIT 5000`); err != nil {
		a.log.Error("删除历史内容失败", "error", err)
	}
}
