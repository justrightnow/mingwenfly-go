---- MODULE TransferOverdraft ----
EXTENDS Integers

CONSTANT Atomic

VARIABLES a, b, c, p1, p2

vars == <<a, b, c, p1, p2>>

Init == a = 1 /\ b = 0 /\ c = 0 /\ p1 = "idle" /\ p2 = "idle"

\* Fixed implementation: check funds and debit atomically.
AtomicT1 ==
    /\ Atomic /\ p1 = "idle" /\ a > 0
    /\ a' = a - 1 /\ b' = b + 1 /\ p1' = "done"
    /\ UNCHANGED <<c, p2>>

AtomicT2 ==
    /\ Atomic /\ p2 = "idle" /\ a > 0
    /\ a' = a - 1 /\ c' = c + 1 /\ p2' = "done"
    /\ UNCHANGED <<b, p1>>

\* Buggy implementation: check balance, then update later.
Check1 ==
    /\ ~Atomic /\ p1 = "idle" /\ a > 0
    /\ p1' = "checked"
    /\ UNCHANGED <<a, b, c, p2>>

Debit1 ==
    /\ ~Atomic /\ p1 = "checked"
    /\ a' = a - 1 /\ b' = b + 1 /\ p1' = "done"
    /\ UNCHANGED <<c, p2>>

Check2 ==
    /\ ~Atomic /\ p2 = "idle" /\ a > 0
    /\ p2' = "checked"
    /\ UNCHANGED <<a, b, c, p1>>

Debit2 ==
    /\ ~Atomic /\ p2 = "checked"
    /\ a' = a - 1 /\ c' = c + 1 /\ p2' = "done"
    /\ UNCHANGED <<b, p1>>

Stutter == UNCHANGED vars

Next == AtomicT1 \/ AtomicT2 \/ Check1 \/ Debit1 \/ Check2 \/ Debit2 \/ Stutter

Spec == Init /\ [][Next]_vars

NoOverdraft == a >= 0
Conservation == a + b + c = 1

====
