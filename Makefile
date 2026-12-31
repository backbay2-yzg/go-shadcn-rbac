.PHONY: preflight gen-api test-go test-go-pg build-go build-web dev-go dev-web dev-docs build-docs up up-mysql down

preflight:
	node .agents/skills/rbac-verify/scripts/preflight.mjs

gen-api:
	cd web && pnpm gen:api

test-go:
	cd backends/go && go test ./...

test-go-pg:
	cd backends/go && RBAC_TEST_EMBEDDED_PG=1 go test -v ./...

build-go:
	cd backends/go && go build -o bin/server ./cmd/server

build-web:
	cd web && pnpm build

dev-go:
	cd backends/go && go run ./cmd/server serve

dev-web:
	cd web && pnpm dev

dev-docs:
	cd docs-site && pnpm dev

build-docs:
	cd docs-site && pnpm build

# up / up-mysql 需要提供 >=32 字符的 JWT_SECRET，例如：
#   JWT_SECRET="replace-with-a-strong-secret-at-least-32-chars" make up
up:
	docker compose -f deploy/docker-compose.yml up -d --build

up-mysql:
	docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.mysql.yml up -d --build

down:
	JWT_SECRET=$${JWT_SECRET:-placeholder-for-compose-down-0123456} docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.mysql.yml down
