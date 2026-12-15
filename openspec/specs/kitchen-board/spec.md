# kitchen-board Specification

## Purpose

Defines what the kitchen "Comandas" board shows cooks about each order and line, and how it keeps every pending order noticeable and readable on any screen size.

## Requirements

### Requirement: Each line shows when it arrived

Every line on a kitchen card SHALL show the time the line was created, as hours and minutes in the restaurant's time zone, whatever the device's time zone. The time SHALL show on every line, pending or completed, including lines added to the order after its first line.

#### Scenario: A second round joins an existing card

- **GIVEN** a card for table 4 whose first line arrived at 19:42
- **WHEN** a new line for table 4 arrives at 20:20
- **THEN** the first line shows 07:42 p. m. and the new line shows 08:20 p. m.

#### Scenario: Completed line keeps its arrival time

- **WHEN** a line that arrived at 19:42 is completed at 19:55
- **THEN** the line shows its arrival time 07:42 p. m. and its completion time 07:55 p. m.

#### Scenario: Device in another time zone

- **GIVEN** the restaurant's time zone is America/Bogota and the device's is UTC
- **WHEN** a line created at 01:42 UTC is shown
- **THEN** its arrival time reads 08:42 p. m.

### Requirement: Plate names never overlap the line's controls

A line's product name SHALL wrap onto further lines when it does not fit, and SHALL never be drawn under the countdown or the line's buttons.

#### Scenario: A long single-word name

- **WHEN** a line's product name is a single word wider than the space beside the countdown
- **THEN** the name breaks onto a second line and the countdown stays fully visible

### Requirement: The board uses the screen's width

The board SHALL span the full width of the screen without a fixed maximum width. Its columns SHALL be at least 380px wide, grow to at most 520px minimum width as the screen widens, and share any leftover space equally.

#### Scenario: A 2560px-wide screen

- **WHEN** the board is shown in a 2560px-wide window
- **THEN** every card is wider than 500px

#### Scenario: A narrow screen

- **WHEN** the board is shown in a window narrower than 380px
- **THEN** cards take the full width in one column

### Requirement: Off-screen orders are announced

While at least one card on the board is entirely outside the visible part of the screen, the board SHALL show a bar fixed to the bottom of the screen with the number of off-screen cards and, for the off-screen card with the least remaining time, its table and countdown. When no card is off screen the bar SHALL NOT show.

#### Scenario: Four cards fit, two do not

- **GIVEN** six pending cards, of which four are visible
- **WHEN** the board is shown
- **THEN** the bar reads that 2 orders are off screen and names the more urgent of the two with its countdown

#### Scenario: All cards visible

- **WHEN** every card is at least partly visible
- **THEN** no bar is shown

#### Scenario: Scrolled down past older cards

- **GIVEN** the cook has scrolled down so the first cards are above the screen
- **WHEN** an off-screen card above is the most urgent
- **THEN** the bar names that card and points up

### Requirement: The off-screen bar shows urgency and leads to the card

The bar SHALL use the same urgency colors as the line countdowns, for the most urgent off-screen line's remaining time. Tapping the bar SHALL scroll the screen so that card is visible.

#### Scenario: Overdue order below the fold

- **GIVEN** an off-screen card with a line 2 minutes past due
- **WHEN** the bar is shown
- **THEN** the bar uses the overdue color and shows -2:00 for that card

#### Scenario: Tapping the bar

- **WHEN** the cook taps the bar
- **THEN** the screen scrolls until the named card is visible

#### Scenario: Completed lines do not count

- **GIVEN** an off-screen card whose only overdue line is already completed
- **WHEN** the most urgent off-screen line is chosen
- **THEN** that completed line is ignored
