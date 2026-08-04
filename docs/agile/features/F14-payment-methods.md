# F14 — Payment Methods

- **Epic:** E6 Payments & Payouts · **Release:** R2 · **Services:** payment-service
## Description
Riders add a card, tokenized at the PSP; we store only the token + brand/last4. No raw card
data ever touches our database.

## User stories
- US-060 — Add a payment method (tokenized via PSP stub)
- US-061 — List my payment methods
- US-062 — Set a default and remove a method

## Feature acceptance criteria
- Only PSP token + brand/last4 are stored; no PAN/CVV in our DB (verified by test/schema).
- A rider must have a default method before confirming a trip.

## Out of scope
Wallets, cash, multiple-currency methods.
