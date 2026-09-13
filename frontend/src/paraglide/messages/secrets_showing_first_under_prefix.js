/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ limit: NonNullable<unknown> }} Secrets_Showing_First_Under_PrefixInputs */

const en_secrets_showing_first_under_prefix = /** @type {(inputs: Secrets_Showing_First_Under_PrefixInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Showing the first ${i?.limit} keys under that prefix. A longer prefix reaches the rest.`)
};

const en_xa2_secrets_showing_first_under_prefix = /** @type {(inputs: Secrets_Showing_First_Under_PrefixInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Šĥòŵìñĝ ťĥè ƒìŕšť ${i?.limit} ķèýš ùñðèŕ ťĥàť þŕèƒìҳ. À łòñĝèŕ þŕèƒìҳ ŕèàçĥèš ťĥè ŕèšť. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Showing the first {limit} keys under that prefix. A longer prefix reaches the rest." |
*
* @param {Secrets_Showing_First_Under_PrefixInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_showing_first_under_prefix = /** @type {((inputs: Secrets_Showing_First_Under_PrefixInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Showing_First_Under_PrefixInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_showing_first_under_prefix(inputs)
	return en_secrets_showing_first_under_prefix(inputs)
});