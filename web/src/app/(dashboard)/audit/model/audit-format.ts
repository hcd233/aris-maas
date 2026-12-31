import { formatTokenCount } from "@/lib/utils";

export function formatTokenPair(input: number, output: number): string {
  return `${formatTokenCount(input)} / ${formatTokenCount(output)}`;
}

export function formatCacheTokens(write: number, read: number): string | null {
  if (write === 0 && read === 0) return null;
  return `ca: ${formatTokenCount(read)} / ${formatTokenCount(write)}`;
}

const PROTOCOL_LABELS: Record<string, string> = {
  "openai-chat-completion": "Chat Completions",
  "openai-response": "Response",
  "anthropic-message": "Messages",
  "openai-decision": "Decision",
};

export function formatProtocol(protocol: string): string {
  if (!protocol) return "—";
  return PROTOCOL_LABELS[protocol] || protocol;
}
