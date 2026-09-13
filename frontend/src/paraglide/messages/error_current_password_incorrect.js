/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Current_Password_IncorrectInputs */

const en_error_current_password_incorrect = /** @type {(inputs: Error_Current_Password_IncorrectInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The current password is incorrect.`)
};

const en_xa2_error_current_password_incorrect = /** @type {(inputs: Error_Current_Password_IncorrectInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè çùŕŕèñť þàššŵòŕð ìš ìñçòŕŕèçť. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "The current password is incorrect." |
*
* @param {Error_Current_Password_IncorrectInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_current_password_incorrect = /** @type {((inputs?: Error_Current_Password_IncorrectInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Current_Password_IncorrectInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_current_password_incorrect(inputs)
	return en_error_current_password_incorrect(inputs)
});