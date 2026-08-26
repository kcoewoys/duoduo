.PHONY: deps up down api web test test-integration test-e2e load

deps:
	cd web && npm install
	cd server && go mod download

up:
	docker compose up -d

down:
	docker compose down

api:
	cd server && go run ./cmd/api

web:
	cd web && npm run dev

test:
	cd server && go test ./...
	cd web && npm run typecheck && npm test

test-integration:
	cd server && MYSQL_DSN='duoduo:duoduo@tcp(127.0.0.1:3306)/duoduo_test?parseTime=true&charset=utf8mb4&loc=UTC' go test -tags=integration ./internal/app -run TestConcurrentClaim -count=1

test-e2e:
	cd web && npm run test:e2e

load:
	k6 run server/loadtest/queue.js
