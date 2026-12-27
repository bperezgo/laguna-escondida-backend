export type BoardSide = "left" | "right";

export interface BoardView {
  scrollLeft: number;
  width: number;
}

export interface CardBox {
  id: string;
  left: number;
  width: number;
}

// Zoomed and fractional-width screens report positions off by less than a pixel.
const TOLERANCE_PX = 1;

const hiddenLeft = (view: BoardView, card: CardBox) =>
  card.left < view.scrollLeft - TOLERANCE_PX;

const hiddenRight = (view: BoardView, card: CardBox) =>
  card.left + card.width > view.scrollLeft + view.width + TOLERANCE_PX;

export function cutOffCards(
  view: BoardView,
  cards: CardBox[]
): Record<BoardSide, string[]> {
  const cutOff: Record<BoardSide, string[]> = { left: [], right: [] };
  for (const card of cards) {
    if (hiddenLeft(view, card)) cutOff.left.push(card.id);
    else if (hiddenRight(view, card)) cutOff.right.push(card.id);
  }
  return cutOff;
}

export function nextScrollLeft(
  view: BoardView,
  cards: CardBox[],
  side: BoardSide
): number {
  if (side === "right") {
    const next = cards.find(
      (card) =>
        card.left > view.scrollLeft + TOLERANCE_PX && hiddenRight(view, card)
    );
    return next ? next.left : view.scrollLeft;
  }
  const previous = cards.filter((card) => hiddenLeft(view, card)).pop();
  return previous
    ? Math.max(0, previous.left + previous.width - view.width)
    : view.scrollLeft;
}
