FROM node:20

WORKDIR /root

RUN npm install -g @anthropic-ai/claude-code

COPY claude.json .claude.json

CMD ["claude"]