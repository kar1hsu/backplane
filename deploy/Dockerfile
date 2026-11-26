FROM golang:1.25-alpine AS go-build
WORKDIR /app
RUN apk add --no-cache git ca-certificates
ENV CGO_ENABLED=0 \
    GOPROXY=https://goproxy.cn,direct \
    GOSUMDB=sum.golang.google.cn
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal

FROM go-build AS api-build
COPY apps/api ./apps/api
RUN --mount=type=cache,target=/root/.cache/go-build go build -ldflags="-s -w" -o /out/api ./apps/api

FROM node:20-alpine AS frontend
WORKDIR /app/apps/admin/web
COPY apps/admin/web/package*.json ./
RUN npm ci
COPY apps/admin/web/ ./
RUN npm run build

FROM go-build AS admin-build
COPY apps/admin/*.go ./apps/admin/
COPY apps/admin/internal ./apps/admin/internal
COPY apps/admin/web/*.go ./apps/admin/web/
COPY --from=frontend /app/apps/admin/web/dist ./apps/admin/web/dist
RUN --mount=type=cache,target=/root/.cache/go-build go build -ldflags="-s -w" -o /out/admin ./apps/admin

FROM go-build AS migrate-build
COPY apps/migrate ./apps/migrate
RUN --mount=type=cache,target=/root/.cache/go-build go build -ldflags="-s -w" -o /out/migrate ./apps/migrate

FROM go-build AS worker-build
COPY apps/worker ./apps/worker
RUN --mount=type=cache,target=/root/.cache/go-build go build -ldflags="-s -w" -o /out/worker ./apps/worker

FROM go-build AS scheduler-build
COPY apps/scheduler ./apps/scheduler
RUN --mount=type=cache,target=/root/.cache/go-build go build -ldflags="-s -w" -o /out/scheduler ./apps/scheduler

FROM alpine:3.19 AS runtime
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY config/config.yaml.example ./config/config.yaml

FROM runtime AS admin
COPY --from=admin-build /out/admin ./admin
COPY apps/admin/config/rbac_model.conf ./config/
EXPOSE 8081
CMD ["./admin"]

FROM runtime AS migrate
COPY --from=migrate-build /out/migrate ./migrate
CMD ["./migrate"]

FROM runtime AS worker
COPY --from=worker-build /out/worker ./worker
CMD ["./worker"]

FROM runtime AS scheduler
COPY --from=scheduler-build /out/scheduler ./scheduler
CMD ["./scheduler"]

FROM runtime AS api
COPY --from=api-build /out/api ./api
EXPOSE 8080
CMD ["./api"]
