# Production image: SvelteKit SPA embedded into the Go binary.
FROM node:24-alpine AS web
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.27-alpine AS api
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=web /web/build/ ./internal/web/dist/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/looksmax ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/looksmax-seed ./cmd/seed

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /out/ /usr/local/bin/
COPY --from=api /src/seed /seed
ENV APP_ENV=production HTTP_ADDR=:8080 METRICS_ADDR=:9464
EXPOSE 8080 9464
ENTRYPOINT ["/usr/local/bin/looksmax"]
CMD ["serve"]
