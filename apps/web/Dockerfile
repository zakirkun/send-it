# Multi-stage multi-arch standalone Next.js 15 container for Send-It Web Console & Landing
FROM node:20-alpine AS deps
WORKDIR /app
RUN corepack enable && corepack prepare pnpm@10 --activate
COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile

FROM node:20-alpine AS builder
WORKDIR /app
RUN corepack enable && corepack prepare pnpm@10 --activate
COPY --from=deps /app/node_modules ./node_modules
COPY . .
ENV NEXT_TELEMETRY_DISABLED=1
RUN pnpm run build

FROM node:20-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production
ENV NEXT_TELEMETRY_DISABLED=1
ENV PORT=3000
ENV HOSTNAME="0.0.0.0"
RUN addgroup -S sendit && adduser -S -u 10001 -G sendit sendit
COPY --from=builder --chown=sendit:sendit /app/.next/standalone ./
COPY --from=builder --chown=sendit:sendit /app/.next/static ./.next/static
USER sendit
EXPOSE 3000
CMD ["node", "server.js"]
