FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/skinapi ./cmd/skinapi && mkdir -p /data/cache

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/skinapi /skinapi
COPY --from=build --chown=nonroot:nonroot /data /data
ENV PORT=8080 CACHE_DIR=/data/cache
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/skinapi"]
