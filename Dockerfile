# Render builds this image. Native Go on Render cannot pin a version and go.mod needs 1.27.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Migrations are embedded in the binary, so the final image needs nothing else.
RUN CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o /out/api ./cmd/api

# Distroless static includes CA certificates (needed for TLS to Neon and Supabase) and runs as non-root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
# The API reads PORT, which Render sets.
ENTRYPOINT ["/api"]
