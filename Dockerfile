FROM node:22-alpine AS web
ARG NPM_REGISTRY=https://registry.npmmirror.com
ENV npm_config_registry=${NPM_REGISTRY}
WORKDIR /src/frontend/xiaolanhe-web
COPY frontend/xiaolanhe-web/package*.json ./
RUN npm ci
COPY frontend/xiaolanhe-web/ ./
RUN npm run build

FROM golang:1.23-alpine AS build
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /xiaolanhe ./cmd/xiaolanhe \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /ingest-steam ./cmd/ingest-steam \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /ingest-community ./cmd/ingest-community \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /eval-live ./cmd/eval-live \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /ingest-knowledge-wiki ./cmd/ingest-knowledge-wiki \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /normalize-knowledge-graph ./cmd/normalize-knowledge-graph

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 xiaolanhe
WORKDIR /app
COPY --from=build /xiaolanhe ./xiaolanhe
COPY --from=build /ingest-steam ./ingest-steam
COPY --from=build /ingest-community ./ingest-community
COPY --from=build /eval-live ./eval-live
COPY --from=build /ingest-knowledge-wiki ./ingest-knowledge-wiki
COPY --from=build /normalize-knowledge-graph ./normalize-knowledge-graph
COPY --from=build /src/prompts ./prompts
COPY --from=web /src/frontend/xiaolanhe-web/dist ./frontend/xiaolanhe-web/dist
USER xiaolanhe
EXPOSE 8088
ENTRYPOINT ["./xiaolanhe"]
