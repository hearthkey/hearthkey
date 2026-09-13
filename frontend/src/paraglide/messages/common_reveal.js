/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Common_RevealInputs */

const en_common_reveal = /** @type {(inputs: Common_RevealInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Reveal`)
};

const en_xa2_common_reveal = /** @type {(inputs: Common_RevealInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ŕèѵèàł ъеz]`)
};

/**
* | output |
* | --- |
* | "Reveal" |
*
* @param {Common_RevealInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const common_reveal = /** @type {((inputs?: Common_RevealInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Common_RevealInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_common_reveal(inputs)
	return en_common_reveal(inputs)
});