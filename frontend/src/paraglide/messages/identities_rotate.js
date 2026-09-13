/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_RotateInputs */

const en_identities_rotate = /** @type {(inputs: Identities_RotateInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Rotate secret`)
};

const en_xa2_identities_rotate = /** @type {(inputs: Identities_RotateInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ŕòťàťè šèçŕèť ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Rotate secret" |
*
* @param {Identities_RotateInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_rotate = /** @type {((inputs?: Identities_RotateInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_RotateInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_rotate(inputs)
	return en_identities_rotate(inputs)
});