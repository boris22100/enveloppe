# Étape 1 : Build Frontend (Svelte 5 + PWA)
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /build
COPY frontend/package*.json ./
RUN npm ci --prefer-offline || npm install
COPY frontend/ ./
ARG APP_VERSION=""
RUN APP_VERSION="${APP_VERSION}" npm run build

# Étape 2 : Build Backend Go (avec embed du frontend + timetzdata)
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS backend-builder
RUN apk add --no-cache ca-certificates
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /build
COPY backend/ ./
COPY --from=frontend-builder /build/dist ./static
ARG APP_VERSION=""
RUN LDFLAGS="-s -w"; if [ -n "$APP_VERSION" ]; then LDFLAGS="$LDFLAGS -X main.appVersion=$APP_VERSION"; fi; CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" go build -tags timetzdata -ldflags="$LDFLAGS" -o /jmap-pwa .

# Étape 3 : Image finale minimale (scratch, 0 paquet OS, non-root)
FROM scratch
COPY --from=backend-builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=backend-builder /jmap-pwa /jmap-pwa
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/jmap-pwa"]
