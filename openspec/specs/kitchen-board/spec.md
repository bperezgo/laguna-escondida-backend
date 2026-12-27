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

A line's product name SHALL have the line's full width beside its quantity, with the countdown and the line's buttons on their own row below it. The name SHALL wrap onto further lines when it does not fit, and SHALL never be drawn under the countdown or the line's buttons.

#### Scenario: A long single-word name

- **WHEN** a line's product name is a single word wider than the space beside the quantity
- **THEN** the name breaks onto a second line and the countdown stays fully visible

#### Scenario: A long name on the narrowest card

- **WHEN** a line for "Mojarra frita con patacones y ensalada" shows on a 400px-wide card
- **THEN** the name breaks only between words, and the countdown and both buttons sit below it

### Requirement: The board uses the screen's width

The board SHALL span the full width of the screen without a fixed maximum width. Every card SHALL have the same width: 22% of the screen's width, but at least 400px and at most 520px, and never wider than the board.

#### Scenario: A 2560px-wide screen

- **WHEN** the board is shown in a 2560px-wide window
- **THEN** every card is wider than 500px

#### Scenario: A narrow screen

- **WHEN** the board is shown in a window narrower than 400px
- **THEN** each card takes the board's full width and the next one is reached by scrolling sideways

### Requirement: Off-screen orders are announced

While at least one pending card is not wholly visible past the left or right edge of the row, the board SHALL show a small arrow on that side with the number of such cards. A side with none SHALL show no arrow. Arrows SHALL NOT cover any card, and showing or hiding one SHALL NOT move the cards.

#### Scenario: Four cards fit, two do not

- **GIVEN** six pending cards, of which the first four are visible
- **WHEN** the board is shown
- **THEN** a right arrow shows 2 and there is no left arrow

#### Scenario: All cards visible

- **WHEN** every card is wholly visible
- **THEN** no arrow is shown

#### Scenario: Scrolled down past older cards

- **GIVEN** the cook has scrolled right so the two oldest cards are out of view
- **WHEN** the board is shown
- **THEN** a left arrow shows 2

### Requirement: Exceptions on a plate stand out

On a pending card, a choice marked as an exception SHALL be drawn in a dedicated exception color that no urgency, in-progress or ready state uses. Default choices SHALL be drawn in a neutral color. Every choice SHALL stay visible, in slot order.

#### Scenario: One swap among defaults

- **WHEN** a tilapia arrives with Arroz blanco, Papas as an exception and Ensalada
- **THEN** Papas is drawn in the exception color and the other two in the neutral color

#### Scenario: A plate as configured

- **WHEN** a tilapia arrives with every default
- **THEN** none of its choices uses the exception color

#### Scenario: A line without marks

- **WHEN** a line taken before exceptions were recorded is shown
- **THEN** its choices are all drawn in the neutral color

### Requirement: Notes stand out on a pending line

On a pending card, a line's note SHALL be drawn in the exception color, in bold and no smaller than the line's product name, on a tinted background. A line without a note SHALL show no note area.

#### Scenario: A note on an urgent line

- **GIVEN** a line under 10 minutes from due, drawn with the amber urgency tint
- **WHEN** it carries the note "Sin sal"
- **THEN** the note shows in the exception color, not in amber

#### Scenario: No note

- **WHEN** a line has no note
- **THEN** no note area is shown

### Requirement: Choice names fit their card

On a pending card, a choice name wider than the card SHALL wrap onto further lines inside its own chip, and SHALL NOT be cut off or drawn outside the card.

#### Scenario: A long choice name

- **WHEN** a line carries the choice "Patacón con hogao y queso costeño rallado aparte" on the narrowest card
- **THEN** the whole name is readable inside the card, on more than one line

### Requirement: The board scrolls sideways

Pending cards SHALL sit in a single row, oldest order on the left, that scrolls horizontally when they do not fit. Each card SHALL keep its full height and show all its lines, with no scrolling inside the card. A new order SHALL join at the right without moving what the cook is looking at.

#### Scenario: More orders than fit

- **GIVEN** a screen where four cards fit
- **WHEN** six orders are pending
- **THEN** the four oldest show in one row and the other two are reached by scrolling right

#### Scenario: An order taller than the screen

- **WHEN** an order has more lines than fit in the screen's height
- **THEN** its card shows every line and the page scrolls down to reach them

#### Scenario: A new order arrives while scrolled

- **GIVEN** the cook has scrolled right
- **WHEN** a new order arrives
- **THEN** it is added at the right end and the scroll position does not change

### Requirement: Side arrows lead to the orders on that side

An arrow SHALL show the lowest countdown among the pending lines of its side's cut-off cards, in the line countdowns' urgency colors. Tapping it SHALL scroll the row toward that side by about one screen, stopping with a whole card at the edge and skipping none. Its accessible label SHALL name the side, the number of orders and the most urgent one's table.

#### Scenario: An overdue order to the left

- **GIVEN** the cook has scrolled right past a card with a line 2 minutes past due
- **WHEN** the left arrow is shown
- **THEN** it uses the overdue color and shows -2:00

#### Scenario: Tapping the right arrow

- **GIVEN** three cards fit and the fourth is cut off
- **WHEN** the cook taps the right arrow
- **THEN** the row scrolls until the fourth card is whole at the left edge, or to the end of the row

#### Scenario: Completed lines do not count

- **GIVEN** a cut-off card whose only overdue line is already completed
- **WHEN** the most urgent line on that side is chosen
- **THEN** that completed line is ignored
