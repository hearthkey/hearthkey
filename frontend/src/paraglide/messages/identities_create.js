/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_CreateInputs */

const en_identities_create = /** @type {(inputs: Identities_CreateInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Create identity`)
};

const en_xa2_identities_create = /** @type {(inputs: Identities_CreateInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çŕèàťè ìðèñťìťý ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Create identity" |
*
* @param {Identities_CreateInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_create = /** @type {((inputs?: Identities_CreateInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_CreateInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_create(inputs)
	return en_identities_create(inputs)
});