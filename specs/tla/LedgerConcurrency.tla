---- MODULE LedgerConcurrency ----
EXTENDS Integers

CONSTANT Atomic

VARIABLES bal, c1, c2, r1, r2

vars == <<bal, c1, c2, r1, r2>>

Init ==
    /\ bal = 2
    /\ c1 = "idle" /\ c2 = "idle"
    /\ r1 = -1 /\ r2 = -1

DoneCount ==
    (IF c1 = "done" THEN 1 ELSE 0) + (IF c2 = "done" THEN 1 ELSE 0)

\* Fixed implementation: read-modify-write under a transaction/row lock.
AtomicTx1 ==
    /\ Atomic /\ c1 = "idle"
    /\ bal' = bal - 1
    /\ c1' = "done"
    /\ UNCHANGED <<c2, r1, r2>>

AtomicTx2 ==
    /\ Atomic /\ c2 = "idle"
    /\ bal' = bal - 1
    /\ c2' = "done"
    /\ UNCHANGED <<c1, r1, r2>>

\* Buggy implementation: each client reads the balance, then writes later.
Read1 ==
    /\ ~Atomic /\ c1 = "idle"
    /\ r1' = bal
    /\ c1' = "read"
    /\ UNCHANGED <<bal, c2, r2>>

Write1 ==
    /\ ~Atomic /\ c1 = "read"
    /\ bal' = r1 - 1
    /\ c1' = "done"
    /\ UNCHANGED <<c2, r1, r2>>

Read2 ==
    /\ ~Atomic /\ c2 = "idle"
    /\ r2' = bal
    /\ c2' = "read"
    /\ UNCHANGED <<bal, c1, r1>>

Write2 ==
    /\ ~Atomic /\ c2 = "read"
    /\ bal' = r2 - 1
    /\ c2' = "done"
    /\ UNCHANGED <<c1, r1, r2>>

Stutter == UNCHANGED vars

Next == AtomicTx1 \/ AtomicTx2 \/ Read1 \/ Write1 \/ Read2 \/ Write2 \/ Stutter

Spec == Init /\ [][Next]_vars

\* Two successful decrements must reduce the balance by exactly two.
NoLostUpdate == bal = 2 - DoneCount

====
