/**
* | output |
* | --- |
* | "Every browser and terminal signed in as {name} is signed out, this one included. Machine identities are not affected." |
*
* @param {Account_Sign_Out_Everywhere_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_sign_out_everywhere_description: ((inputs: Account_Sign_Out_Everywhere_DescriptionInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Account_Sign_Out_Everywhere_DescriptionInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Account_Sign_Out_Everywhere_DescriptionInputs = {
    name: NonNullable<unknown>;
};
