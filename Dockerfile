# syntax=docker/dockerfile:1

# Stage 1: Build TailwindCSS v4 + esbuild TypeScript bundle + copy vendored Datastar
FROM node:22-bookworm-slim AS assets
WORKDIR /app

COPY package.json tsconfig.json ./
COPY ui ./ui
COPY content ./content

RUN npm install --no-audit --no-fund && npm run build

# Stage 2: Generate templ Go code, run unit tests with race detector, build static Go binary
FROM golang:1-bookworm AS builder
WORKDIR /app

RUN go install github.com/a-h/templ/cmd/templ@latest

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=assets /app/ui/static/dist ./ui/static/dist

RUN templ generate && go test -race -v ./...
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# Stage 3: Hardened nonroot distroless runtime
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /

COPY --from=builder /out/server /server

USER nonroot:nonroot
EXPOSE 8080

ENTRYPOINT ["/server"]
