---- MODULE SplitPairIdentity ----
EXTENDS Integers

CONSTANT Distinct

VARIABLES activePairs, balanceA, balanceB

vars == <<activePairs, balanceA, balanceB>>

Init == activePairs = 0 /\ balanceA = 0 /\ balanceB = 0

\* Two splits in one group, each moving one unit from A to B.
Create ==
    /\ activePairs = 0
    /\ activePairs' = 2
    /\ balanceA' = -2
    /\ balanceB' = 2

\* Delete reverses each pair. With field-based PairKey, identical splits
\* collapse to one representative and only one pair is reversed.
Delete ==
    /\ activePairs = 2
    /\ activePairs' = 0
    /\ balanceA' = IF Distinct THEN 0 ELSE -1
    /\ balanceB' = IF Distinct THEN 0 ELSE 1

Restore ==
    /\ activePairs = 0
    /\ activePairs' = 2
    /\ balanceA' = IF Distinct THEN -2 ELSE -2
    /\ balanceB' = IF Distinct THEN 2 ELSE 2

Stutter == UNCHANGED vars

Next == Create \/ Delete \/ Restore \/ Stutter

Spec == Init /\ [][Next]_vars

\* Every active split pair contributes -1 to A and +1 to B.
BalancesMatchJournal == balanceA = -activePairs /\ balanceB = activePairs

====
