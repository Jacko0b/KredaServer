FROM golang:1.27-alpine AS build
# SQLite jest napisany w C.
RUN apk add --no-cache gcc musl-dev
WORKDIR /kod
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN sh buduj.sh /kreda

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /kreda /kreda
ENTRYPOINT ["/kreda"]
