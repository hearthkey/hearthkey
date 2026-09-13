/**
* | output |
* | --- |
* | "Account: {name}" |
*
* @param {Account_Menu_LabelInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_menu_label: ((inputs: Account_Menu_LabelInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Account_Menu_LabelInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Account_Menu_LabelInputs = {
    name: NonNullable<unknown>;
};
