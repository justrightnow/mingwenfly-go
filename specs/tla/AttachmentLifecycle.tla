---- MODULE AttachmentLifecycle ----
EXTENDS Integers

CONSTANT UploadCleanup, DeleteFileFirst

VARIABLES fileExists, dbRecord

vars == <<fileExists, dbRecord>>

Init == fileExists = FALSE /\ dbRecord = FALSE

UploadOk ==
    /\ ~fileExists /\ ~dbRecord
    /\ fileExists' = TRUE /\ dbRecord' = TRUE

UploadDbFail ==
    /\ ~fileExists /\ ~dbRecord
    /\ dbRecord' = FALSE
    /\ fileExists' = IF UploadCleanup THEN FALSE ELSE TRUE

DeleteFileStep ==
    /\ DeleteFileFirst
    /\ fileExists /\ dbRecord
    /\ fileExists' = FALSE
    /\ UNCHANGED dbRecord

DeleteRecordStep ==
    /\ DeleteFileFirst
    /\ ~fileExists /\ dbRecord
    /\ dbRecord' = FALSE
    /\ UNCHANGED fileExists

DeleteRecordFirstBuggy ==
    /\ ~DeleteFileFirst
    /\ fileExists /\ dbRecord
    /\ dbRecord' = FALSE
    /\ UNCHANGED fileExists

Stutter == UNCHANGED vars

Next == \/ UploadOk \/ UploadDbFail \/ DeleteFileStep \/ DeleteRecordStep \/ DeleteRecordFirstBuggy \/ Stutter

Spec == Init /\ [][Next]_vars

NoOrphanFile == fileExists => dbRecord

====
