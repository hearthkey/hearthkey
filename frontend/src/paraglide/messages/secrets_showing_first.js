/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ limit: NonNullable<unknown> }} Secrets_Showing_FirstInputs */

const en_secrets_showing_first = /** @type {(inputs: Secrets_Showing_FirstInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Showing the first ${i?.limit} keys. A longer prefix reaches the rest.`)
};

const en_xa2_secrets_showing_first = /** @type {(inputs: Secrets_Showing_FirstInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Šĥòŵìñĝ ťĥè ƒìŕšť ${i?.limit} ķèýš. À łòñĝèŕ þŕèƒìҳ ŕèàçĥèš ťĥè ŕèšť. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Showing the first {limit} keys. A longer prefix reaches the rest." |
*
* @param {Secrets_Showing_FirstInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_showing_first = /** @type {((inputs: Secrets_Showing_FirstInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Showing_FirstInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_showing_first(inputs)
	return en_secrets_showing_first(inputs)
});