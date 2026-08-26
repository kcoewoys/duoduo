# 朵朵

手机端 FIFO 短内容领取平台。前端使用 Nuxt 3 + TypeScript + Tailwind，后端使用 Go + Gin + Redis + MySQL。

## 项目结构

```
├── web/          # 前端：Nuxt 3 应用（含单元测试与 Playwright e2e）
├── server/       # 后端：Go API（含迁移与 k6 压测脚本）
├── docker/       # 本地依赖的初始化脚本
└── compose.yaml  # MySQL + Redis 本地环境
```

## 本地启动

要求：Node.js、Go 1.23+、Docker。

```bash
cp .env.example .env
docker compose up -d
cd server && go run ./cmd/api
cd web && npm install && npm run dev
```

打开 <http://127.0.0.1:3000>。开发环境使用 Cloudflare Turnstile 官方测试密钥。

## 验证

```bash
make test
make test-integration
make test-e2e
k6 run server/loadtest/queue.js
```

## 关键规则

- 首页只展示最早发布且未领取、未过期的 10 条内容。
- 每条内容只能被一个非发布者设备领取一次。
- 内容 24 小时过期、48 小时后删除；设备累计计数永久保留。
- 同设备每分钟最多发布 10 条、北京时间每天最多 300 条。
- Redis 故障时停止发布和领取，不把高并发流量转移到 MySQL。
