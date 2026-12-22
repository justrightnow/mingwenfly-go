---- MODULE CSVRowAtomicity ----
EXTENDS Integers

CONSTANT ValidateFirst

VARIABLES txCreated, tagsResolved, rowError

vars == <<txCreated, tagsResolved, rowError>>

Init == txCreated = FALSE /\ tagsResolved = FALSE /\ rowError = FALSE

FixedImportOk ==
    /\ ValidateFirst /\ ~txCreated /\ ~rowError
    /\ txCreated' = TRUE /\ tagsResolved' = TRUE
    /\ UNCHANGED rowError

FixedTagFail ==
    /\ ValidateFirst /\ ~txCreated /\ ~rowError
    /\ rowError' = TRUE
    /\ UNCHANGED <<txCreated, tagsResolved>>

BuggyCreateTx ==
    /\ ~ValidateFirst /\ ~txCreated /\ ~rowError
    /\ txCreated' = TRUE
    /\ UNCHANGED <<tagsResolved, rowError>>

BuggyTagFail ==
    /\ ~ValidateFirst /\ txCreated /\ ~tagsResolved /\ ~rowError
    /\ rowError' = TRUE
    /\ UNCHANGED <<txCreated, tagsResolved>>

BuggyTagOk ==
    /\ ~ValidateFirst /\ txCreated /\ ~tagsResolved /\ ~rowError
    /\ tagsResolved' = TRUE
    /\ UNCHANGED <<txCreated, rowError>>

Stutter == UNCHANGED vars

Next == \/ FixedImportOk \/ FixedTagFail \/ BuggyCreateTx \/ BuggyTagFail \/ BuggyTagOk \/ Stutter

Spec == Init /\ [][Next]_vars

CompleteTransaction == txCreated => tagsResolved

====
