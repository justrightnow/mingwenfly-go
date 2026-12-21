---- MODULE LedgerRepair ----
EXTENDS Integers

CONSTANT Atomic

VARIABLES journal, balance, snapshot, phase

vars == <<journal, balance, snapshot, phase>>

Init == journal = 0 /\ balance = 0 /\ snapshot = 0 /\ phase = "idle"

\* A normal transaction commits journal lines and balance together.
CreateTx ==
    /\ journal = 0
    /\ journal' = 1
    /\ balance' = balance + 1
    /\ UNCHANGED <<snapshot, phase>>

\* Fixed implementation: lock, read journal, recompute and write atomically.
RepairAtomic ==
    /\ Atomic /\ phase = "idle"
    /\ balance' = journal
    /\ phase' = "done"
    /\ UNCHANGED <<journal, snapshot>>

\* Buggy implementation: read a snapshot, then write it later without locks.
RepairSnapshot ==
    /\ ~Atomic /\ phase = "idle"
    /\ snapshot' = journal
    /\ phase' = "snap"
    /\ UNCHANGED <<journal, balance>>

RepairWrite ==
    /\ ~Atomic /\ phase = "snap"
    /\ balance' = snapshot
    /\ phase' = "done"
    /\ UNCHANGED <<journal, snapshot>>

Stutter == UNCHANGED vars

Next == CreateTx \/ RepairAtomic \/ RepairSnapshot \/ RepairWrite \/ Stutter

Spec == Init /\ [][Next]_vars

BalanceMatchesJournal == balance = journal

====
