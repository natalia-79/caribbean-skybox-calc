# syntax=docker/dockerfile:1

# ---- Build the React/Vite frontend -----------------------------------------
FROM node:22-alpine AS build
WORKDIR /app

COPY package.json package-lock.json ./
RUN npm ci

COPY index.html tsconfig.json tsconfig.app.json tsconfig.node.json vite.config.ts ./
COPY public ./public
COPY src ./src

# Container builds read /gateway-config from the running Nginx container.
ENV VITE_LANDED_QUOTE_RUNTIME_CONFIG=true
RUN npm run build

# ---- Serve with Nginx, proxying /api/ to the Go rate engine -----------------
FROM nginxinc/nginx-unprivileged:1.27-alpine AS runtime

ENV RATE_ENGINE_UPSTREAM=rate-engine:8081
ENV LANDED_QUOTE_GATEWAY_UPSTREAM=landed-quote-gateway:8085
ENV WEB_GATEWAY_URL=/gateway
ENV WEB_GATEWAY_TIMEOUT_MS=8000
ENV NGINX_ENVSUBST_FILTER=^(RATE_ENGINE_UPSTREAM|LANDED_QUOTE_GATEWAY_UPSTREAM|WEB_GATEWAY_URL|WEB_GATEWAY_TIMEOUT_MS)$
COPY nginx.conf /etc/nginx/templates/default.conf.template
COPY --chmod=755 scripts/web-gateway-dns.sh /docker-entrypoint.d/21-web-gateway-dns.sh
COPY --from=build /app/dist /usr/share/nginx/html

EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
