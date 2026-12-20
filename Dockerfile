FROM node:24-alpine AS web
WORKDIR /build
RUN npm install -g pnpm@11.25.0
COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile --ignore-scripts
COPY frontend/ .
RUN pnpm build

FROM golang:1.27.1-alpine AS backend
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY *.go schema.sql ./
COPY --from=web /build/dist ./frontend/dist
RUN CGO_ENABLED=0 go build -trimpath -o /server .

FROM alpine:3.23
WORKDIR /app
RUN mkdir data && chown 10001:10001 data
COPY --from=backend /server /app/server
USER 10001
ENTRYPOINT ["/app/server"]
