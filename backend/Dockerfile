# One Dockerfile for every app of the Nest monorepo. @featuretrace/sdk comes
# from npm like any other dependency.
#   docker build --build-arg APP=catalog-api backend

FROM node:22-alpine AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
ARG APP
RUN test -n "$APP" && npx nest build "$APP"

FROM node:22-alpine
ENV NODE_ENV=production
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --no-audit --no-fund && npm cache clean --force
ARG APP
COPY --from=build /src/dist/apps/${APP}/main.js ./main.js
USER node
EXPOSE 3000
CMD ["node", "main.js"]
