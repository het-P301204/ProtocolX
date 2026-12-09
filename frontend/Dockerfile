# syntax=docker/dockerfile:1.7
# ProtocolX frontend — multi-stage build producing a Next.js standalone server.

FROM node:24-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

FROM node:24-alpine AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
# Rewrites are resolved at build time in standalone output: pass the internal API URL here.
ARG PX_API_INTERNAL_URL=http://api:8080
ARG NEXT_PUBLIC_API_URL=
ENV PX_API_INTERNAL_URL=${PX_API_INTERNAL_URL} \
    NEXT_PUBLIC_API_URL=${NEXT_PUBLIC_API_URL}
COPY --from=deps /app/node_modules ./node_modules
COPY . .
RUN npm run build

FROM node:24-alpine AS runtime
WORKDIR /app
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    PORT=3000 \
    HOSTNAME=0.0.0.0
RUN addgroup -S -g 10001 px && adduser -S -u 10001 -G px px
COPY --from=build --chown=px:px /app/.next/standalone ./
COPY --from=build --chown=px:px /app/.next/static ./.next/static
COPY --from=build --chown=px:px /app/public ./public
USER px
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:3000/ >/dev/null || exit 1
CMD ["node", "server.js"]
