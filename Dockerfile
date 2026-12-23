FROM golang:1.27-alpine AS build
WORKDIR /kod
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /kreda ./cmd/kreda

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /kreda /kreda
ENTRYPOINT ["/kreda"]
