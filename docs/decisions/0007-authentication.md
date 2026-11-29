# 0007. Autenticação: JWT access + refresh tokens rotativos

- Status: Accepted
- Date: 2026-11-29
- Deciders: project owner, agent MiMo

## Context
v0.1 expõe a API de dispositivos na rede. O perfil deixa o mecanismo de autenticação como OPEN, necessário entre v0.1 e v0.3; a regra de segurança é que nada fique sem proteção em rede. Agentes usam mecanismo separado (ADR 0010), portanto este ADR cobre apenas clientes humanos (Flutter web/desktop).

## Opções
1. **JWT access token (≤ 15 min) + refresh token aleatório rotativo** (hash armazenado server-side, rotação no uso, revogação de toda a família ao reuso de token rotado); senhas com bcrypt custo ≥ 12; ambos os tokens em cookies `httpOnly + Secure + SameSite=Strict` (web); rate-limit e lockout em login, refresh e registro; mensagens de erro uniformes (sem enumeração de usuários); autorização deny-by-default aplicada na camada de serviço; tabela de eventos de auditoria (login/falha/negação). Dependências de runtime: `golang.org/x/crypto/bcrypt`, `github.com/golang-jwt/jwt/v5`.
2. Sessões server-side (ID aleatório em cookie) — simples, mantém estado no servidor; menos adequado quando agentes entrarem (ADR 0010 usa mecanismo de token distinto de qualquer forma).
3. JWT access apenas, sem refresh — revogação de token comprometido é difícil; descartada.

## Decisão
Opção 1. O access token curto limita o dano de roubo; refresh rotativo com hash server-side permite revogação e detecção de roubo de família; cookies httpOnly removem a superfície de XSS; bcrypt custo ≥ 12 atende ao mínimo do OWASP (Argon2id só se disponível — não está na stdlib Go; trocar depois exige novo ADR). Rate limiter em memória por IP+endpoint por enquanto (Redis exige ADR separado — não entra agora).

## Consequências
- Novas tabelas: `users`, `refresh_tokens`, `audit_events` (migrações versionadas, nunca editadas após aplicar).
- Chave de assinatura JWT via env `JWT_SECRET`, fail-fast no startup se vazia; `.env.example` com placeholder, nunca commitar valor real.
- Cada endpoint novo tem regra de authz e teste por papel; nenhuma string montada para SQL; nenhum segredo em log.
- Revisit trigger: agentes (separado, ADR 0010), mobile push (FCM precisa de armazenamento diferente — novo ADR), Redis para rate-limit compartilhado entre instâncias.
