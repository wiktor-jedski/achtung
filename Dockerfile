FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS go-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go build -o /usr/local/bin/protoc-gen-go google.golang.org/protobuf/cmd/protoc-gen-go

FROM node:26.13.0-bookworm-slim@sha256:add5c17c14752c54d2f3d519ec46a3815684d41c33f198bcb09fb998f7dcbf68 AS web
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-fund --no-audit --ignore-scripts
COPY --from=go-build /usr/local/bin/protoc-gen-go bin/protoc-gen-go
COPY proto proto
COPY buf.gen.yaml ./
RUN npm run generate
COPY web web
COPY licenses licenses
COPY vite.config.ts tsconfig.json ./
RUN npm run build

FROM go-build AS build
COPY internal internal
COPY --from=web /src/internal/wire internal/wire
COPY --from=web /src/dist dist
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /achtung .

FROM scratch
COPY --from=build /achtung /achtung
USER 65532:65532
ENV ACHTUNG_ADDR=:8080 ACHTUNG_OPS_ADDR=:9090
EXPOSE 8080
ENTRYPOINT ["/achtung"]
