Feature: A hierarchy row loads its children when it is first opened
  Synthetic asynchronous hierarchy-row model. Each scenario is a claim about
  every order of presses, replies and failures within the model's bounds.

  Scenario: Opening shows the busy row before the request is held
    Given the row is collapsed and not loaded
    When I press the row
    Then the busy row is committed before the children are requested
    And the row is expanded and busy with no children

  Scenario: Collapsing abandons the held request
    Given the row is busy
    When I press the row
    Then the row is collapsed
    And the row awaits no request, held or ended

  Scenario: An obsolete reply cannot reopen the row or overwrite it
    Given the row is busy
    When I press the row
    And an abandoned reply arrives
    Then the reply changes nothing and commits nothing

  Scenario: The awaited reply shows its own children
    Given the row is busy
    When the awaited reply arrives
    Then the row shows the children of that reply

  Scenario: A failure is shown and opening again asks again
    Given the row is busy
    When the awaited request fails
    Then the row shows the failure
    Given the row is collapsed and not loaded
    When I press the row
    Then the busy row is committed before the children are requested

  Scenario: The surface never lies
    Given the row is collapsed and not loaded
    When I press the row
    Then the surface always shows the row's own view
    And the row is always busy exactly while a wanted request is held

  # Derived in REQUIREMENTS.md, REOPEN-1 to REOPEN-4. Both openings are of the
  # same row, so the row's identity cannot tell their replies apart.
  Scenario: Reopening the same row takes only its newest opening's reply
    Given the row was never opened
    When I press the row
    Then the row is expanded and busy with no children
    Given the row is busy
    When I press the row
    Then the row is collapsed
    And the row awaits no request, held or ended
    Given the row is collapsed and not loaded
    When I press the row
    Then the row is expanded and busy with no children
    Given the row is busy
    When an abandoned reply arrives
    Then the reply changes nothing and commits nothing
    And the row is expanded and busy with no children
    Given the row is busy
    When the awaited reply arrives
    Then the row shows the children of that reply
    Given the row shows the newest opening's children
    When an earlier opening's reply arrives again
    Then the reply changes nothing and commits nothing
    Given the row shows the newest opening's children
    When the newest opening's reply arrives again
    Then the reply changes nothing and commits nothing
    And the row always shows what its newest opening alone would show

  Scenario: A repeated reply does nothing while a newer opening waits
    Given the row is busy
    When an earlier opening's reply arrives again
    Then the reply changes nothing and commits nothing
    And the row is expanded and busy with no children
