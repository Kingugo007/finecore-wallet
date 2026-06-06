# ---- build stage ----
# Match this tag to your `go version` (your go.mod says go 1.26.x).
FROM golang:1.26-alpine AS build
WORKDIR /src

# Cache dependencies first (rebuilds are fast when only code changes).
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest (including openapi.yaml, which //go:embed needs at build time).
COPY . .

# Build a fully static binary so it runs on a tiny base image.
# main.go is at the module root, so the build target is "."
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/server .

# ---- run stage ----
FROM alpine:3.20
RUN adduser -D -u 10001 appuser
COPY --from=build /bin/server /bin/server
USER appuser
EXPOSE 8080
ENTRYPOINT ["/bin/server"]
