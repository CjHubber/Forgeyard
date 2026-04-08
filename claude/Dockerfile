FROM node:20

RUN apt-get update && apt-get install -y curl && rm -rf /var/lib/apt/lists/*

WORKDIR /root

RUN npm install -g @anthropic-ai/claude-code

COPY CLAUDE.md /root/CLAUDE.md           

COPY settings.json /root/.claude/settings.json

CMD ["claude"]