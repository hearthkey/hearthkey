/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Status_BuiltInputs */

const en_status_built = /** @type {(inputs: Status_BuiltInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Built`)
};

const en_xa2_status_built = /** @type {(inputs: Status_BuiltInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ɓùìłť ъеz]`)
};

/**
* | output |
* | --- |
* | "Built" |
*
* @param {Status_BuiltInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_built = /** @type {((inputs?: Status_BuiltInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_BuiltInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_built(inputs)
	return en_status_built(inputs)
});