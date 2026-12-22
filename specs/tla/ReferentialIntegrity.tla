---- MODULE ReferentialIntegrity ----
EXTENDS Integers

CONSTANT Cleanup

VARIABLES catExists, catRef, tagExists, tagRef, budgetExists, budgetRef, groupExists, groupRef

vars == <<catExists, catRef, tagExists, tagRef, budgetExists, budgetRef, groupExists, groupRef>>

Init ==
    /\ catExists = TRUE /\ catRef = FALSE
    /\ tagExists = TRUE /\ tagRef = FALSE
    /\ budgetExists = TRUE /\ budgetRef = FALSE
    /\ groupExists = TRUE /\ groupRef = FALSE

CreateTxRefs ==
    /\ catExists /\ tagExists /\ budgetExists
    /\ ~catRef /\ ~tagRef /\ ~budgetRef
    /\ catRef' = TRUE /\ tagRef' = TRUE /\ budgetRef' = TRUE
    /\ UNCHANGED <<catExists, tagExists, budgetExists, groupExists, groupRef>>

CreateRuleRef ==
    /\ groupExists /\ ~groupRef
    /\ groupRef' = TRUE
    /\ UNCHANGED <<catExists, catRef, tagExists, tagRef, budgetExists, budgetRef, groupExists>>

DeleteCategory ==
    /\ catExists
    /\ catExists' = FALSE
    /\ catRef' = IF Cleanup THEN FALSE ELSE catRef
    /\ UNCHANGED <<tagExists, tagRef, budgetExists, budgetRef, groupExists, groupRef>>

DeleteTag ==
    /\ tagExists
    /\ tagExists' = FALSE
    /\ tagRef' = IF Cleanup THEN FALSE ELSE tagRef
    /\ UNCHANGED <<catExists, catRef, budgetExists, budgetRef, groupExists, groupRef>>

DeleteBudget ==
    /\ budgetExists
    /\ budgetExists' = FALSE
    /\ budgetRef' = IF Cleanup THEN FALSE ELSE budgetRef
    /\ UNCHANGED <<catExists, catRef, tagExists, tagRef, groupExists, groupRef>>

DeleteGroup ==
    /\ groupExists
    /\ groupExists' = FALSE
    /\ groupRef' = IF Cleanup THEN FALSE ELSE groupRef
    /\ UNCHANGED <<catExists, catRef, tagExists, tagRef, budgetExists, budgetRef>>

Stutter == UNCHANGED vars

Next ==
    \/ CreateTxRefs \/ CreateRuleRef
    \/ DeleteCategory \/ DeleteTag \/ DeleteBudget \/ DeleteGroup
    \/ Stutter

Spec == Init /\ [][Next]_vars

NoDanglingRefs ==
    /\ (catRef => catExists)
    /\ (tagRef => tagExists)
    /\ (budgetRef => budgetExists)
    /\ (groupRef => groupExists)

====
