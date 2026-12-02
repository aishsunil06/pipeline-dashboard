# Build the API and the loader, then ship only the binaries.
FROM golang:1.26-bookworm AS build
WORKDIR /src

# Dependencies first: this layer is cached until go.mod or go.sum changes.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/loader ./cmd/loader

# Static binaries need no distribution, so the final image carries no shell and
# no package manager for an attacker to reach for.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /out/loader /usr/local/bin/
COPY db/schema.sql /app/db/schema.sql
WORKDIR /app
USER nonroot:nonroot
EXPOSE 8787
ENTRYPOINT ["/usr/local/bin/api"]
CMD ["-addr", "0.0.0.0:8787"]
