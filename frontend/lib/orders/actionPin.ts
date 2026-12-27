// PINs that force a deliberate step before paying or removing a bill, on in the cloud and on the box
// and off when the env var is unset. Not a security control: both values ship in the JS.
export const ORDER_ACTION_PIN = process.env.NEXT_PUBLIC_ORDER_ACTION_PIN ?? "";

export const ORDER_REMOVE_PIN = "4444";

export const isOrderActionPinRequired = ORDER_ACTION_PIN.length > 0;
