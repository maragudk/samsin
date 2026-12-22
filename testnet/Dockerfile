FROM node:24.24.0-bookworm-slim@sha256:57701ab7c5e907b8a28c043c4ae5dad66156fc2016bc05602f07d688cf2c0202

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --include=dev --no-fund --no-audit --no-update-notifier && npm cache clean --force
COPY start.mjs healthcheck.mjs ./

USER node
CMD ["node", "start.mjs"]
