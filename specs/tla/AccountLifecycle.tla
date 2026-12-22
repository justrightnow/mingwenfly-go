---- MODULE AccountLifecycle ----
EXTENDS Integers

CONSTANT DeleteChecks, AdjustBalance, CurrencyChecks

VARIABLES exists, referenced, initial, net, balance, currency, changedWhileReferenced

vars == <<exists, referenced, initial, net, balance, currency, changedWhileReferenced>>

Init ==
    /\ exists = TRUE
    /\ referenced = FALSE
    /\ initial = 0
    /\ net = 0
    /\ balance = 0
    /\ currency = 0
    /\ changedWhileReferenced = FALSE

CreateTx ==
    /\ exists /\ ~referenced /\ net < 2
    /\ referenced' = TRUE
    /\ net' = net + 1
    /\ balance' = balance + 1
    /\ UNCHANGED <<exists, initial, currency, changedWhileReferenced>>

EditInitial ==
    /\ exists /\ initial < 2
    /\ initial' = initial + 1
    /\ balance' = IF AdjustBalance THEN balance + 1 ELSE balance
    /\ UNCHANGED <<exists, referenced, net, currency, changedWhileReferenced>>

ChangeCurrency ==
    /\ exists
    /\ (CurrencyChecks => ~referenced)
    /\ currency' = 1 - currency
    /\ changedWhileReferenced' = referenced
    /\ UNCHANGED <<exists, referenced, initial, net, balance>>

DeleteAccount ==
    /\ exists
    /\ (DeleteChecks => ~referenced)
    /\ exists' = FALSE
    /\ UNCHANGED <<referenced, initial, net, balance, currency, changedWhileReferenced>>

Stutter == UNCHANGED vars

Next == \/ CreateTx \/ EditInitial \/ ChangeCurrency \/ DeleteAccount \/ Stutter

Spec == Init /\ [][Next]_vars

NoDanglingAccount == ~referenced \/ exists
BalanceMatches == balance = initial + net
CurrencySafe == ~changedWhileReferenced
AllInvariants == NoDanglingAccount /\ BalanceMatches /\ CurrencySafe

====
