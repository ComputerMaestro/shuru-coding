# Problem statement
building digital wallet for deposit , withdrw and transfer amounts between wallets

- User can create a wallet (with zero balance)
- User can deposit amount to wallet (1 and 100000)
- User can withdraw amount from wallet (1 and 100000)
- Transfer between wallet (same limits)
- check balance in wallet
- transaction history


constraints
- any opeation is betwwen 1 to 100000
- wallet cannot go below zero 
- the wallet balance should be atomically updated with any money movement


# Domain models
user
id (PK), name, email (unique)

wallet
id (PK), user id(FK, not null), balance (unsigned int)

TransactionType (enum)
DEPOSIT
WITHDRAW
TRANSFER

LedgerEntry
Debit : represents any debit operation from a wallet
Credit : reprsents any credit operation to a wallet
ledger
id (PK), transaction type, transaction id (FK), amount, wallet id (FK)

transaction (represents a end to end money movement operation (deposit, withdraw, transfer))
id(PK)
from_wallet id(FK)
to wallet id(FK)
created by (FK, not null)
transaction_type TransactionType
idempotancy key (uuid)
status 

transaction states
PENDING (when a transaction is created) -> COMPLETED(immutable after this state) | FAILED (after max retry count)


# APIs

Authentication (userid)

POST /wallets
request: 
response: 
    202 : wallet details 
    400 : if wallet is alredy present


POST /wallets/{:id}/deposit
header: Idempotancy-key

POST /wallets/{:id}/withdraw
header: Idempotancy-key

POST /wallets/{:id}/transfer
header: Idempotancy-key
request body: receiver_wallet_id

GET /wallets/{:id}/balance
GET /wallets/{:id}/history
- user cursor based history fetch on this (with limit of 10)


# validations and error
- wallet not found: 404
- insuffienct balance: 400: validate any money movement so that wallet balance does not go below zero and return:
- out of limit transaction error: 400: if somedoes deposit , withdraw or tansfer more below 1 or above 100000 limit 


# Transactions
- the debit and credit transactions should be atomic with wallet balance update and ledger entry and transaction update
- atomic transaction will take care of concurrent transaction happening to the a single wallet. 

## Transfer FLow
1. Begin
2. Lock the wallet rows , transaction and ledger
3. update the debit to a sender wallet 
4. add row to the ledger  (debit)
5. credit to reciever wallet
6. add row the ledger (credit)
7. update transaction 
8. Commit

## Deposit
1. Begin transaciton
2. Lock rows for wallet and transaction
3. update wallet balance (credit)
4. credit entry in ledger
5. transaction entry update
6. commit

## Withdraw
1. Begin transaciton
2. Lock rows for wallet and transaction
3. update wallet balance (debit)
4. debit entry in ledger
5. transaction entry update
6. commit



# Testing 
- Concurrent transactions of each type 
- withdraw more than wallet balance
- each transaction type with more that limit amount  (1 - 100000)
- retring failed transaction over limit
- try tranasction with same idempotancy key
- try transaction on user without a wallet
