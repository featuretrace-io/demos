# One Dockerfile for every app of the Nest monorepo.
# The build context is the workspace root, so the image can compile against
# the JavaScript SDK in featuretrace.io-SDKs/js.
#   docker build -f demo/backend/Dockerfile --build-arg APP=user-api .

FROM node:22-alpine AS build
WORKDIR /src
COPY featuretrace.io-SDKs/js ./featuretrace.io-SDKs/js
COPY demo/backend/package.json demo/backend/package-lock.json ./demo/backend/
WORKDIR /src/demo/backend
RUN npm ci --no-audit --no-fund
COPY demo/backend/ ./
ARG APP
RUN test -n "$APP" && npx nest build "$APP"

FROM node:22-alpine
ENV NODE_ENV=production
WORKDIR /app
COPY demo/backend/package.json demo/backend/package-lock.json ./
RUN npm ci --omit=dev --no-audit --no-fund && npm cache clean --force
ARG APP
COPY --from=build /src/demo/backend/dist/apps/${APP}/main.js ./main.js
USER node
EXPOSE 3000
CMD ["node", "main.js"]
