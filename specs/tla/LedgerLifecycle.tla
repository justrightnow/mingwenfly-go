---- MODULE LedgerLifecycle ----
EXTENDS Integers

CONSTANT Atomic

VARIABLES journalActive, balanceApplied

vars == <<journalActive, balanceApplied>>

Init == journalActive = FALSE /\ balanceApplied = FALSE

\* Fixed implementation: journal lines and balance deltas commit together.
CreateAtomic ==
    /\ Atomic
    /\ ~journalActive /\ ~balanceApplied
    /\ journalActive' = TRUE
    /\ balanceApplied' = TRUE

DeleteAtomic ==
    /\ Atomic
    /\ journalActive /\ balanceApplied
    /\ journalActive' = FALSE
    /\ balanceApplied' = FALSE

RestoreAtomic ==
    /\ Atomic
    /\ ~journalActive /\ ~balanceApplied
    /\ journalActive' = TRUE
    /\ balanceApplied' = TRUE

\* Buggy implementation: separate writes with crash windows between them.
CreateLines ==
    /\ ~Atomic
    /\ ~journalActive /\ ~balanceApplied
    /\ journalActive' = TRUE
    /\ UNCHANGED balanceApplied

CreateBalances ==
    /\ ~Atomic
    /\ journalActive /\ ~balanceApplied
    /\ UNCHANGED journalActive
    /\ balanceApplied' = TRUE

DeleteMark ==
    /\ ~Atomic
    /\ journalActive /\ balanceApplied
    /\ journalActive' = FALSE
    /\ UNCHANGED balanceApplied

DeleteReverse ==
    /\ ~Atomic
    /\ ~journalActive /\ balanceApplied
    /\ UNCHANGED journalActive
    /\ balanceApplied' = FALSE

RestoreUnmark ==
    /\ ~Atomic
    /\ ~journalActive /\ ~balanceApplied
    /\ journalActive' = TRUE
    /\ UNCHANGED balanceApplied

RestoreReapply ==
    /\ ~Atomic
    /\ journalActive /\ ~balanceApplied
    /\ UNCHANGED journalActive
    /\ balanceApplied' = TRUE

Stutter == UNCHANGED vars

Next ==
    \/ CreateAtomic \/ DeleteAtomic \/ RestoreAtomic
    \/ CreateLines \/ CreateBalances
    \/ DeleteMark \/ DeleteReverse
    \/ RestoreUnmark \/ RestoreReapply \/ Stutter

Spec == Init /\ [][Next]_vars

\* The stored balance must always reflect exactly the active journal lines.
Consistent == journalActive = balanceApplied

====
