---- MODULE PiggyBank ----
EXTENDS Integers

CONSTANT CheckFunds

VARIABLES account, reserved

vars == <<account, reserved>>

Init == account = 10 /\ reserved = 0

Deposit ==
    /\ reserved < 3
    /\ account' = account - 1
    /\ reserved' = reserved + 1

Withdraw ==
    /\ reserved >= -2
    /\ (CheckFunds => reserved >= 1)
    /\ account' = account + 1
    /\ reserved' = reserved - 1

Stutter == UNCHANGED vars

Next == \/ Deposit \/ Withdraw \/ Stutter

Spec == Init /\ [][Next]_vars

ReservedNonNegative == reserved >= 0
SumPreserved == account + reserved = 10

====
