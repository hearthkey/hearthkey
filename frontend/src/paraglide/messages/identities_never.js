/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_NeverInputs */

const en_identities_never = /** @type {(inputs: Identities_NeverInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`never`)
};

const en_xa2_identities_never = /** @type {(inputs: Identities_NeverInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[ñèѵèŕ ъеz]`)
};

/**
* | output |
* | --- |
* | "never" |
*
* @param {Identities_NeverInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_never = /** @type {((inputs?: Identities_NeverInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_NeverInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_never(inputs)
	return en_identities_never(inputs)
});