FROM node:20-slim

RUN apt-get update && apt-get install -y curl docker.io && rm -rf /var/lib/apt/lists/*

WORKDIR /usr/app

COPY package.json .
RUN npm install
COPY . .

CMD ["npm", "start"]