Feature: The progress panel shows only the selected subject
  Synthetic asynchronous progress-panel model.

  Scenario: A late response cannot replace the newly selected EGM progress
    Given task progress is awaited
    When I open the EGM progress
    And an abandoned reply arrives
    Then the reply changes nothing and commits nothing

  Scenario: Selecting a subject shows it busy before asking for it
    Given the panel is not showing EGM progress
    When I open the EGM progress
    Then the busy panel is committed before the progress is requested

  Scenario: Only the selected subject is ever visible
    Given task progress is awaited
    When I open the EGM progress
    And the awaited reply arrives
    Then the panel shows the EGM progress of that reply
    And content on show always belongs to the selected subject
    And the panel is always busy exactly while a wanted request is held

  Scenario: Returning to a subject does not revive its earlier request
    Given task progress is awaited
    When I open the EGM progress
    And I open the task progress
    And any reply arrives again
    Then the reply changes nothing and commits nothing
